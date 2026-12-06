package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Updates come from github.com/b-neless/click:
//  1. the latest GitHub Release that has an .exe attached (tag like v1.2.0 > running version), or
//  2. if the repo has no releases, a click.exe committed to the repo's default branch
//     (updates whenever that file differs from the running exe).
const (
	repoOwner = "b-neless"
	repoName  = "click"
	repoURL   = "https://github.com/" + repoOwner + "/" + repoName
	apiBase   = "https://api.github.com/repos/" + repoOwner + "/" + repoName
)

var httpClient = &http.Client{Timeout: 10 * time.Minute}

type pendingUpdate struct {
	url   string
	size  int64
	label string
}

func versionLabel() string {
	if version == "dev" {
		return "dev build"
	}
	return "v" + strings.TrimPrefix(version, "v")
}

func ghGet(url string, v any) (int, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "click-updater/"+version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	return 200, json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(v)
}

func findUpdate(exePath string) (*pendingUpdate, error) {
	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	code, err := ghGet(apiBase+"/releases/latest", &rel)
	if err != nil {
		return nil, err
	}
	switch code {
	case 200:
		if !newerVersion(rel.TagName, version) {
			return nil, nil
		}
		for _, pass := range []func(string) bool{
			func(n string) bool { return strings.EqualFold(n, "click.exe") },
			func(n string) bool { return strings.HasSuffix(strings.ToLower(n), ".exe") },
		} {
			for _, as := range rel.Assets {
				if pass(as.Name) {
					return &pendingUpdate{url: as.URL, size: as.Size, label: rel.TagName}, nil
				}
			}
		}
		return nil, nil // release without an exe yet
	case 404:
		// no releases: fall back to click.exe in the repo itself
	case 403, 429:
		return nil, errors.New("GitHub rate limit hit, will try again later")
	default:
		return nil, fmt.Errorf("GitHub returned HTTP %d", code)
	}

	var file struct {
		SHA         string `json:"sha"`
		Size        int64  `json:"size"`
		DownloadURL string `json:"download_url"`
	}
	code, err = ghGet(apiBase+"/contents/click.exe", &file)
	if err != nil {
		return nil, err
	}
	if code != 200 || file.SHA == "" || file.DownloadURL == "" {
		return nil, nil // nothing published yet
	}
	own, err := gitBlobSHA(exePath)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(own, file.SHA) {
		return nil, nil
	}
	return &pendingUpdate{url: file.DownloadURL, size: file.Size, label: "the latest click.exe"}, nil
}

func gitBlobSHA(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func newerVersion(tag, cur string) bool {
	a, b := parseVersion(tag), parseVersion(cur)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseVersion(s string) [3]int {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "v")
	var v [3]int
	for i, part := range strings.SplitN(s, ".", 3) {
		for _, c := range part {
			if c < '0' || c > '9' {
				break
			}
			v[i] = v[i]*10 + int(c-'0')
		}
	}
	return v
}

// installUpdate downloads the new exe next to the running one and swaps them.
// Windows lets a running exe be renamed, so: click.exe -> click.exe.old, new -> click.exe.
func installUpdate(exePath string, u *pendingUpdate) error {
	tmp := exePath + ".new"
	if err := download(u.url, u.size, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	old := exePath + ".old"
	os.Remove(old)
	if err := os.Rename(exePath, old); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("can't replace the exe (is it in a protected folder?): %w", err)
	}
	if err := os.Rename(tmp, exePath); err != nil {
		os.Rename(old, exePath)
		os.Remove(tmp)
		return err
	}
	return nil
}

func download(url string, want int64, dst string) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "click-updater/"+version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 512<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if want > 0 && n != want {
		return fmt.Errorf("download incomplete (%d of %d bytes)", n, want)
	}
	head := make([]byte, 2)
	if f, err := os.Open(dst); err == nil {
		io.ReadFull(f, head)
		f.Close()
	}
	if !bytes.Equal(head, []byte("MZ")) {
		return errors.New("downloaded file is not a Windows program")
	}
	return nil
}

// cleanupOld removes the previous exe left behind by an update, once it has exited.
func cleanupOld(exePath string) {
	old := exePath + ".old"
	for i := 0; i < 40; i++ {
		err := os.Remove(old)
		if err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
