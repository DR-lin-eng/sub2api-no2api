package openaivideo

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Edits always replace the byte slice, keeping borrowed input and views immutable.
type document struct{ data []byte }

func newDoc(data []byte) *document               { return &document{data: data} }
func newStringDoc(data string) *document         { return newDoc([]byte(data)) }
func (d *document) Bytes() []byte                { return d.data }
func (d *document) Get(path string) gjson.Result { return jsonview.ParseRaw(d.data).Get(path) }
func (d *document) Set(path string, value any) error {
	next, err := sjson.SetBytes(d.data, path, value)
	if err == nil {
		d.data = next
	}
	return err
}
func (d *document) SetRaw(path, raw string) error { return d.SetRawBytes(path, []byte(raw)) }
func (d *document) SetRawBytes(path string, raw []byte) error {
	next, err := sjson.SetRawBytes(d.data, path, raw)
	if err == nil {
		d.data = next
	}
	return err
}
