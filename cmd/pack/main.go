// SPDX-License-Identifier: Apache-2.0

// Package main builds a plugin archive with Linux permissions on any host.
package main

import (
	"archive/zip"
	"crypto/sha512"
	"debug/elf"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func build(bin, source, arch string, machine elf.Machine) {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, source)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	check(cmd.Run())
	e, err := elf.Open(bin)
	check(err)
	if e.Machine != machine {
		log.Fatalf("expected %s", machine)
	}
	for _, p := range e.Progs {
		if p.Type == elf.PT_INTERP {
			log.Fatal("dynamic binary")
		}
	}
	check(e.Close())
}

func main() {
	manifest, err := os.ReadFile("plugin.json")
	check(err)
	var meta struct {
		Version string `json:"version"`
	}
	check(json.Unmarshal(manifest, &meta))
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[a-z]?$`).MatchString(meta.Version) {
		log.Fatalf("Недопустимая версия %q. Примеры: 1.0.0, 1.0.0a", meta.Version)
	}
	check(os.MkdirAll("dist", 0755))
	dir, err := os.MkdirTemp("", "guitar-tuner-build-")
	check(err)
	defer os.RemoveAll(dir)
	build(filepath.Join(dir, "guitar-tuner"), ".", "arm64", elf.EM_AARCH64)
	build(filepath.Join(dir, "guitar-tuner-server"), "./cmd/server", "amd64", elf.EM_X86_64)
	fileName := "guitar-tuner-" + meta.Version + ".zip"
	path := filepath.Join("dist", fileName)
	f, err := os.Create(path)
	check(err)
	z := zip.NewWriter(f)
	for _, name := range []string{"plugin.json", "guitar-tuner", "guitar-tuner-server", "LICENSE", "NOTICE", "README.md"} {
		src := name
		executable := name == "guitar-tuner" || name == "guitar-tuner-server"
		if executable {
			src = dir + "/" + name
		}
		if name == "LICENSE" || name == "NOTICE" {
			src = "../../форк/OpenCapsule/" + name
		}
		b, err := os.ReadFile(src)
		check(err)
		h := zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0644)
		if executable {
			h.SetMode(0755)
		}
		w, err := z.CreateHeader(&h)
		check(err)
		_, err = w.Write(b)
		check(err)
	}
	check(z.Close())
	check(f.Close())
	archive, err := os.ReadFile(path)
	check(err)
	check(os.WriteFile(path+".sha512", []byte(fmt.Sprintf("%x  %s\n", sha512.Sum512(archive), fileName)), 0644))
}
