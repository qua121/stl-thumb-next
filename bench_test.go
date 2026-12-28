package meshglance

import (
	"os"
	"testing"
)

// STL=file.stl go test -bench . -cpuprofile cpu.out
func BenchmarkSTL(b *testing.B) {
	data, err := os.ReadFile(os.Getenv("STL"))
	if err != nil {
		b.Skip("set STL to the name of a file")
	}
	for i := 0; i < b.N; i++ {
		if _, err := Thumbnail(data, "stl", options(256), true); err != nil {
			b.Fatal(err)
		}
	}
}
