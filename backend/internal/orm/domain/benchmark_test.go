package domain

import (
	"testing"
)

func BenchmarkParseSimpleDomain(b *testing.B) {
	domain := Domain{
		[]interface{}{"name", "=", "Test"},
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := Parse(domain, "res_partner")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseComplexDomain(b *testing.B) {
	domain := Domain{
		"&",
		[]interface{}{"name", "=", "Test"},
		[]interface{}{"email", "!=", ""},
		"|",
		[]interface{}{"active", "=", true},
		[]interface{}{"phone", "ilike", "%123%"},
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := Parse(domain, "res_partner")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseNestedDomain(b *testing.B) {
	domain := Domain{
		"&",
		[]interface{}{"name", "=", "Test"},
		"|",
		[]interface{}{"email", "=", "test@example.com"},
		"&",
		[]interface{}{"active", "=", true},
		[]interface{}{"phone", "!=", ""},
		[]interface{}{"age", ">", 18},
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := Parse(domain, "res_partner")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseDomainWithIN(b *testing.B) {
	domain := Domain{
		[]interface{}{"id", "in", []interface{}{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := Parse(domain, "res_partner")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseDomainWithLargeIN(b *testing.B) {
	ids := make([]interface{}, 1000)
	for i := 0; i < 1000; i++ {
		ids[i] = i + 1
	}
	
	domain := Domain{
		[]interface{}{"id", "in", ids},
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := Parse(domain, "res_partner")
		if err != nil {
			b.Fatal(err)
		}
	}
}

