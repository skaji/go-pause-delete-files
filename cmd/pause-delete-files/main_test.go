package main

import (
	"bytes"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

const deleteFilesHTML = `
<!doctype html>
<html>
  <body>
    <form method="POST" action="/pause/authenquery?ACTION=delete_files">
      <input type="hidden" name="HIDDEN" value="token">
      <table>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.meta"></td>
          <td class="file">Example-0.01.meta</td>
          <td class="modified">Mon, 01 Jun 2026 00:00:00 GMT</td>
        </tr>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.readme"></td>
          <td class="file">Example-0.01.readme</td>
          <td class="modified">Tue, 02 Jun 2026 00:00:00 GMT</td>
        </tr>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.scheduled"></td>
          <td class="file">Example-0.01.scheduled</td>
          <td class="modified">Scheduled for deletion (due at Tue, 30 Jun 2026 04:06:23 GMT)</td>
        </tr>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.tar.gz"></td>
          <td class="file indexed">Example-0.01.tar.gz [indexed]</td>
          <td class="modified">Wed, 03 Jun 2026 00:00:00 GMT</td>
        </tr>
      </table>
      <input type="submit" name="SUBMIT_pause99_delete_files_delete" value="delete selected files">
    </form>
  </body>
</html>
`

func TestConfirmDelete(t *testing.T) {
	var prompt bytes.Buffer
	if err := confirmDelete(strings.NewReader("yes\n"), &prompt, 25); err != nil {
		t.Fatal(err)
	}

	want := "Are you sure to delete 25 files? "
	if prompt.String() != want {
		t.Fatalf("prompt = %q, want %q", prompt.String(), want)
	}
}

func TestConfirmDeleteCanceled(t *testing.T) {
	var prompt bytes.Buffer
	err := confirmDelete(strings.NewReader("no\n"), &prompt, 25)
	if err == nil {
		t.Fatal("confirmDelete() succeeded")
	}
	if err.Error() != "delete canceled" {
		t.Fatalf("error = %q, want delete canceled", err)
	}
}

func TestParseFiles(t *testing.T) {
	parser := &deleteFormParser{}
	got, err := parser.parseFiles(strings.NewReader(deleteFilesHTML))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"Example-0.01.meta\t2026-06-01T00:00:00Z\tNA",
		"Example-0.01.readme\t2026-06-02T00:00:00Z\tNA",
		"Example-0.01.tar.gz\t2026-06-03T00:00:00Z\tindexed",
	}
	var gotTSV []string
	for _, file := range got {
		gotTSV = append(gotTSV, file.tsv())
	}
	if !reflect.DeepEqual(gotTSV, want) {
		t.Fatalf("parseFiles() = %#v, want %#v", gotTSV, want)
	}
}

func TestParseDeleteForm(t *testing.T) {
	parser := &deleteFormParser{}
	got, err := parser.parseDeleteForm(strings.NewReader(deleteFilesHTML))
	if err != nil {
		t.Fatal(err)
	}

	if got.action != deleteFilesURL {
		t.Fatalf("action = %q, want %q", got.action, deleteFilesURL)
	}
	if got.submitValue != "delete selected files" {
		t.Fatalf("submitValue = %q", got.submitValue)
	}

	wantFiles := []*listedFile{
		{name: "Example-0.01.meta", modified: "2026-06-01T00:00:00Z", indexed: "NA"},
		{name: "Example-0.01.readme", modified: "2026-06-02T00:00:00Z", indexed: "NA"},
		{name: "Example-0.01.tar.gz", modified: "2026-06-03T00:00:00Z", indexed: "indexed"},
	}
	if !reflect.DeepEqual(got.files, wantFiles) {
		t.Fatalf("files = %#v, want %#v", got.files, wantFiles)
	}

	wantValues := url.Values{"HIDDEN": []string{"token"}}
	if !reflect.DeepEqual(got.values, wantValues) {
		t.Fatalf("values = %#v, want %#v", got.values, wantValues)
	}
}

func TestDeleteFormMissingFiles(t *testing.T) {
	form := &deleteForm{
		files: []*listedFile{
			{name: "Example-0.01.meta"},
			{name: "Example-0.01.readme"},
		},
	}

	got := form.missingFiles([]string{
		"Example-0.01.meta",
		"Missing-0.01.tar.gz",
		"Example-0.01.readme",
		"Missing-0.01.tar.gz",
		"Missing-0.02.tar.gz",
	})

	want := []string{
		"Missing-0.01.tar.gz",
		"Missing-0.02.tar.gz",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missingFiles() = %#v, want %#v", got, want)
	}
}

func TestReadDeleteList(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "delete-list-*")
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(`
# comment
Example-0.01.meta	2026-06-01 00:00:00	NA

Example-0.01.readme	2026-06-02 00:00:00	NA
Example-0.01.tar.gz extra fields are not split without tabs
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := readDeleteList(file.Name())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"Example-0.01.meta",
		"Example-0.01.readme",
		"Example-0.01.tar.gz extra fields are not split without tabs",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readDeleteList() = %#v, want %#v", got, want)
	}
}
