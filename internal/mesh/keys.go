package mesh

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
)

func validKey(key string) bool {
	decoded, err := base64.StdEncoding.Strict().DecodeString(key)
	return err == nil && len(key) == 44 && len(decoded) == 32 && !bytes.Equal(decoded, make([]byte, 32))
}

// Keygen creates an owner-only private key file and writes its public key to out.
func Keygen(path string, out io.Writer) error {
	private, err := command("", "wg", "genkey")
	if err != nil {
		return err
	}
	if !validKey(strings.TrimSpace(private)) {
		return errors.New("wg returned an invalid private key")
	}
	public, err := command(private, "wg", "pubkey")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(f, private)
	err = errors.Join(writeErr, f.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	_, err = io.WriteString(out, public)
	return err
}

func readPrivateKey(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("private key must be a regular file accessible only by its owner (chmod 600)")
	}
	data, err := io.ReadAll(io.LimitReader(f, 129))
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if len(data) > 128 || !validKey(key) {
		return "", errors.New("invalid private key file")
	}
	return key, nil
}

// PublicKey derives the public key from an existing protected private key file.
func PublicKey(path string) (string, error) {
	private, err := readPrivateKey(path)
	if err != nil {
		return "", err
	}
	public, err := command(private, "wg", "pubkey")
	return strings.TrimSpace(public), err
}
