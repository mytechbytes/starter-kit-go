package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// Decode reads a JSON body into value. A field value does not name is a mistake, and so is anything after the object.
// The size is limited by middleware.
func Decode(r *http.Request, value any) error {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		return New(http.StatusUnsupportedMediaType, CodeBadRequest, "Send the request as application/json.")
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return New(http.StatusRequestEntityTooLarge, CodeBadRequest, "The request is too large.")
		}
		return BadRequest("The request could not be read.")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return BadRequest("The request holds more than one value.")
	}
	return nil
}

// ListParams say which page of a list is asked for, and in what order.
type ListParams struct {
	Page, PageSize int
	// Sort is a column's name; Descending reverses it.
	Sort       string
	Descending bool
}

// Offset is how many rows come before the page.
func (p ListParams) Offset() int { return (p.Page - 1) * p.PageSize }

// MaxPageSize bounds how much one request can ask for.
const MaxPageSize = 100

// ParseList reads page, pageSize and sort ("-name" for descending). The first of sorts is used when none is asked for;
// anything not among them is refused.
func ParseList(r *http.Request, sorts ...string) (ListParams, error) {
	query := r.URL.Query()
	params := ListParams{Page: 1, PageSize: 10}
	number := func(name string, into *int, most int) error {
		raw := query.Get(name)
		if raw == "" {
			return nil
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > most {
			return InvalidField(name, fmt.Sprintf("Use a whole number from 1 to %d.", most))
		}
		*into = n
		return nil
	}
	if err := errors.Join(number("page", &params.Page, 1_000_000), number("pageSize", &params.PageSize, MaxPageSize)); err != nil {
		var refusal *Error
		errors.As(err, &refusal)
		return ListParams{}, refusal
	}
	sort := query.Get("sort")
	if sort == "" {
		sort = sorts[0]
	}
	params.Sort, params.Descending = strings.CutPrefix(sort, "-")
	for _, allowed := range sorts {
		if strings.TrimPrefix(allowed, "-") == params.Sort {
			return params, nil
		}
	}
	return ListParams{}, InvalidField("sort", "This list cannot be ordered that way.")
}

// List is one page of a list.
type List[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// NewList describes the page that params asked for.
func NewList[T any](items []T, total int, params ListParams) List[T] {
	if items == nil {
		items = []T{}
	}
	return List[T]{Items: items, Total: total, Page: params.Page, PageSize: params.PageSize}
}
