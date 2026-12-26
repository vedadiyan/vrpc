package vrpc

import (
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/vedadiyan/vapor"
)

// setParams copies the parameters of a pattern to the fields of a struct. A field
// is found by its JSON name or its Go name, ignoring case. Parameters replace
// values from the body. Those without a matching field are ignored.
func setParams(params vapor.ParamStore, target reflect.Value) error {
	if len(params) == 0 || target.Kind() != reflect.Struct {
		return nil
	}
	for name, value := range params {
		field, ok := findField(target, name)
		if !ok {
			continue
		}
		if err := setField(field, value); err != nil {
			return &statusError{status: http.StatusBadRequest, err: fmt.Errorf("invalid parameter %q", name)}
		}
	}
	return nil
}

// findField returns the exported field of target with the given name. The JSON
// name is preferred to the Go name.
func findField(target reflect.Value, name string) (reflect.Value, bool) {
	typ := target.Type()
	out, found := reflect.Value{}, false
	for i := range typ.NumField() {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if strings.EqualFold(tag, name) {
			return target.Field(i), true
		}
		if strings.EqualFold(field.Name, name) {
			out, found = target.Field(i), true
		}
	}
	return out, found
}

// setField converts value to the type of field and stores it.
func setField(field reflect.Value, value string) error {
	if field.Kind() == reflect.Pointer {
		target := reflect.New(field.Type().Elem())
		if err := setField(target.Elem(), value); err != nil {
			return err
		}
		field.Set(target)
		return nil
	}

	switch field.Kind() {
	case reflect.String:
		{
			field.SetString(value)
			return nil
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		{
			out, err := strconv.ParseInt(value, 10, field.Type().Bits())
			if err != nil {
				return err
			}
			field.SetInt(out)
			return nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		{
			out, err := strconv.ParseUint(value, 10, field.Type().Bits())
			if err != nil {
				return err
			}
			field.SetUint(out)
			return nil
		}
	case reflect.Float32, reflect.Float64:
		{
			out, err := strconv.ParseFloat(value, field.Type().Bits())
			if err != nil {
				return err
			}
			field.SetFloat(out)
			return nil
		}
	case reflect.Bool:
		{
			out, err := strconv.ParseBool(value)
			if err != nil {
				return err
			}
			field.SetBool(out)
			return nil
		}
	default:
		{
			return fmt.Errorf("unsupported type %v", field.Type())
		}
	}
}
