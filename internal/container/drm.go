package container

import (
	"encoding/xml"
	"errors"
	"fmt"

	"github.com/benweidig/tilepress/internal/book"
)

// ErrDRM reports a book whose content is encrypted.
var ErrDRM = errors.New("the book is DRM-protected")

const encryptionPath = "META-INF/encryption.xml"

// fontObfuscation lists the algorithms that only scramble embedded fonts.
// A book using nothing else is not DRM-protected.
var fontObfuscation = map[string]bool{
	"http://www.idpf.org/2008/embedding": true,
	"http://ns.adobe.com/pdf/enc#RC":     true,
}

// markerFiles are files that only DRM schemes put into a container.
var markerFiles = map[string]string{
	"META-INF/rights.xml":   "Adobe ADEPT",
	"META-INF/sinf.xml":     "Apple FairPlay",
	"META-INF/license.lcpl": "Readium LCP",
}

// CheckDRM returns ErrDRM when b holds encrypted content beyond font obfuscation.
func CheckDRM(b book.Book) error {
	for _, e := range b.Entries {
		if scheme, ok := markerFiles[e.Name]; ok {
			return fmt.Errorf("%w (%s)", ErrDRM, scheme)
		}
	}
	enc, ok := b.Entry(encryptionPath)
	if !ok {
		return nil
	}
	var doc struct {
		Data []struct {
			Method struct {
				Algorithm string `xml:"Algorithm,attr"`
			} `xml:"EncryptionMethod"`
		} `xml:"EncryptedData"`
	}
	if err := xml.Unmarshal(enc.Data, &doc); err != nil {
		return fmt.Errorf("%w (unreadable %s: %v)", ErrDRM, encryptionPath, err)
	}
	for _, d := range doc.Data {
		if !fontObfuscation[d.Method.Algorithm] {
			return fmt.Errorf("%w (encryption algorithm %s)", ErrDRM, d.Method.Algorithm)
		}
	}
	return nil
}
