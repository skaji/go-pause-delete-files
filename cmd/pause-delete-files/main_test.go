package main

import (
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
        </tr>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.readme"></td>
          <td class="file">Example-0.01.readme</td>
        </tr>
        <tr>
          <td><input type="checkbox" name="pause99_delete_files_FILE" value="Example-0.01.tar.gz"></td>
          <td class="file">Example-0.01.tar.gz</td>
        </tr>
      </table>
      <input type="submit" name="SUBMIT_pause99_delete_files_delete" value="delete selected files">
    </form>
  </body>
</html>
`

func TestParseFiles(t *testing.T) {
	parser := &deleteFormParser{}
	got, err := parser.parseFiles(strings.NewReader(deleteFilesHTML))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"Example-0.01.meta",
		"Example-0.01.readme",
		"Example-0.01.tar.gz",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseFiles() = %#v, want %#v", got, want)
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

	wantFiles := []string{
		"Example-0.01.meta",
		"Example-0.01.readme",
		"Example-0.01.tar.gz",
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
		files: []string{
			"Example-0.01.meta",
			"Example-0.01.readme",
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
Example-0.01.meta

Example-0.01.readme extra fields are ignored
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

	want := []string{"Example-0.01.meta", "Example-0.01.readme"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readDeleteList() = %#v, want %#v", got, want)
	}
}
