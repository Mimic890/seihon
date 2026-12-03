package natsort

import (
	"sort"
	"testing"
)

func TestSortsNumbersAsNumbers(t *testing.T) {
	got := []string{"10.jpg", "2.jpg", "1.jpg", "001.jpg"}
	sort.Slice(got, func(i, j int) bool { return Less(got[i], got[j]) })
	want := []string{"1.jpg", "001.jpg", "2.jpg", "10.jpg"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestOrdersChaptersByNumber(t *testing.T) {
	got := []string{"Глава 10.cbz", "Глава 9.cbz", "Глава 1.cbz", "Глава 2.cbz"}
	sort.Slice(got, func(i, j int) bool { return Less(got[i], got[j]) })
	want := []string{"Глава 1.cbz", "Глава 2.cbz", "Глава 9.cbz", "Глава 10.cbz"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestPutsPrologueBeforeNumberedPages(t *testing.T) {
	if !Less("000. Пролог.cbz", "001. Глава 1.cbz") {
		t.Fatal("prologue should sort first")
	}
	if !Less("9.5.png", "10.png") {
		t.Fatal("9.5 should sort before 10")
	}
}

func TestComparesPlainText(t *testing.T) {
	if !Less("abc", "abd") {
		t.Fatal("text should compare lexically")
	}
	if !Less("ab", "b") {
		t.Fatal("a prefix sorts before the longer string")
	}
}
