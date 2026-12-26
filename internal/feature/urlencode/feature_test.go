package urlencodefeature

import "testing"

func TestURLEncodeDecodeFeature(t *testing.T) {
	var copied string
	f := New(func(s string) error {
		copied = s
		return nil
	})

	// Root instant decode for percent-encoded text.
	rootRes := f.Match("https%3A%2F%2Fexample.com%2F%E6%B5%8B%E8%AF%95")
	if len(rootRes) != 1 || rootRes[0].Title != "https://example.com/测试" {
		t.Fatalf("root decode = %+v", rootRes)
	}
	if err := rootRes[0].Execute(); err != nil {
		t.Fatal(err)
	}
	if copied != "https://example.com/测试" {
		t.Fatalf("copied = %q", copied)
	}

	// Plain text in root search does not produce noise.
	if plain := f.Match("hello world"); len(plain) != 0 {
		t.Fatalf("plain root match = %+v, want empty", plain)
	}

	// Scoped mode encodes plain text with both Query and Path variants.
	encRes := f.MatchScoped("hello 世界")
	if len(encRes) != 2 || encRes[0].Title != "hello+%E4%B8%96%E7%95%8C" || encRes[1].Title != "hello%20%E4%B8%96%E7%95%8C" {
		t.Fatalf("scoped encode = %+v", encRes)
	}

	// Scoped mode places decoded value first when input is encoded.
	decRes := f.MatchScoped("hello%20world")
	if len(decRes) < 2 || decRes[0].Title != "hello world" {
		t.Fatalf("scoped decode = %+v", decRes)
	}
}
