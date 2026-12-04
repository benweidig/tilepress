package book

import (
	"testing"
)

const metaOPF = `<package xmlns="http://www.idpf.org/2007/opf" xmlns:opf="http://www.idpf.org/2007/opf" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:isbn:123</dc:identifier>
    <dc:creator opf:role="aut">A &amp; B</dc:creator>
    <dc:creator id="c2">C</dc:creator>
    <meta refines="#c2" property="role">edt</meta>
    <meta name="cover" content="img"/>
    <dc:language>en</dc:language>
    <dc:language>fr</dc:language>
  </metadata>
  <manifest/>
</package>`

func TestMetadataListsTheChildren(t *testing.T) {
	// ACT
	els, err := Metadata([]byte(metaOPF))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, el := range els {
		got = append(got, el.Prefix+":"+el.Name+"="+el.Text)
	}
	want := []string{"dc:identifier=urn:isbn:123", "dc:creator=A & B", "dc:creator=C", ":meta=edt", ":meta=", "dc:language=en", "dc:language=fr"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("element %d = %q, want %q", i, got[i], want[i])
		}
	}
	if els[1].Attr("role") != "aut" || els[2].Attr("id") != "c2" {
		t.Error("attributes not read")
	}
}

func TestEditMetadata(t *testing.T) {
	// ACT
	out, err := EditMetadata([]byte(metaOPF), map[int]MetaEdit{
		2: {Name: "contributor"},
		5: {Text: "de"},
		6: {Remove: true},
	}, `<dc:source>x</dc:source>`)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	want := `<package xmlns="http://www.idpf.org/2007/opf" xmlns:opf="http://www.idpf.org/2007/opf" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:isbn:123</dc:identifier>
    <dc:creator opf:role="aut">A &amp; B</dc:creator>
    <dc:contributor id="c2">C</dc:contributor>
    <meta refines="#c2" property="role">edt</meta>
    <meta name="cover" content="img"/>
    <dc:language>de</dc:language>
    <dc:source>x</dc:source>
  </metadata>
  <manifest/>
</package>`
	if string(out) != want {
		t.Errorf("got\n%s", out)
	}
}

func TestEditMetadataAppendsOnOneLine(t *testing.T) {
	// ACT
	out, err := EditMetadata([]byte(`<package><metadata><dc:title>t</dc:title></metadata></package>`), nil, `<dc:language>en</dc:language>`)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if want := `<package><metadata><dc:title>t</dc:title> <dc:language>en</dc:language></metadata></package>`; string(out) != want {
		t.Errorf("got %s", out)
	}
}
