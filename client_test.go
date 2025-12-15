package swapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/slcjordan/swapi/mocks"
	"github.com/slcjordan/swapi/models"
	"go.uber.org/mock/gomock"
)

type TestCase struct {
	Name       string
	Expect     []Expect
	Assert     []Assert
	RetryLimit int
}

// custom parameter matching
var _ gomock.Matcher = MatchAll[int]{}

type MatchFunc[T any] func(T) bool

type MatchAll[T any] []MatchFunc[T]

func (m MatchAll[T]) Matches(x any) bool {

	val, ok := x.(T)
	if !ok {
		if x != nil || any(val) != nil {
			return false
		}
	}
	for _, curr := range m {
		if !curr(val) {
			return false
		}
	}
	return true
}

func (m MatchAll[T]) String() string {
	var x T
	return fmt.Sprintf("match %d MatchFunc(s) for %T (all must pass)", len(m), x)
}

func ValidateMethod(method string) MatchFunc[*http.Request] {
	return func(req *http.Request) bool {
		return req.Method == method
	}
}

func ValidateErrIs(expected error) MatchFunc[error] {
	return func(actual error) bool {
		return errors.Is(actual, expected)
	}
}

func ValidateErrNil(actual error) bool {
	return actual == nil
}

// functional options for expect calls
type Mocks struct {
	RoundTripper    *mocks.MockRoundTripper
	FilmListDecoder *mocks.MockFilmListDecoder
	RetryPolicy     *mocks.MockRetryPolicy
}

func NewMocks(c *gomock.Controller) *Mocks {
	return &Mocks{
		RoundTripper:    mocks.NewMockRoundTripper(c),
		FilmListDecoder: mocks.NewMockFilmListDecoder(c),
		RetryPolicy:     mocks.NewMockRetryPolicy(c),
	}
}

type Expect func(m *Mocks)

func SuccessfulRoundTripFull(f ...MatchFunc[*http.Request]) Expect {
	return func(m *Mocks) {
		RetryErrRecoverable(true, ValidateErrNil)(m)
		NextRetryDelay(0, 0)(m)
		SuccessfulRoundTrip(f...)(m)
	}
}

func SuccessfulRoundTrip(f ...MatchFunc[*http.Request]) Expect {
	return func(m *Mocks) {
		m.RoundTripper.EXPECT().RoundTrip(MatchAll[*http.Request](f)).Return(&http.Response{}, nil)
	}
}

func RetryErrRecoverable(ok bool, f ...MatchFunc[error]) Expect {
	return func(m *Mocks) {
		m.RetryPolicy.EXPECT().IsRecoverable(MatchAll[error](f)).Return(ok)
	}
}

func NextRetryDelay(i int, delay time.Duration) Expect {
	return func(m *Mocks) {
		m.RetryPolicy.EXPECT().NextDelay(gomock.Any(), i).Return(delay)
	}
}

type fakeNetErr struct {
	timeout   bool
	temporary bool
	msg       string
}

func (f fakeNetErr) Timeout() bool   { return f.timeout }
func (f fakeNetErr) Temporary() bool { return f.temporary }
func (f fakeNetErr) Error() string   { return f.msg }

func RoundTripError(err error) Expect {
	return func(m *Mocks) {
		m.RoundTripper.EXPECT().RoundTrip(gomock.Any()).Return(nil, err)
	}
}

func DecodeEmptyFilmList(m *Mocks) {
	m.FilmListDecoder.EXPECT().DecodeFilmList(gomock.Any()).Return(nil, nil)
}

// functional options for assert calls
type Result struct {
	Err      error
	FilmList []models.Film
}

type Assert func(*testing.T, Result)

func NilError(t *testing.T, r Result) {
	if r.Err != nil {
		t.Fatalf("expected nil error but got %T: %q", r.Err, r.Err.Error())
	}
}

func ErrIs(err error) Assert {
	return func(t *testing.T, r Result) {
		if r.Err == nil {
			t.Fatalf("expected non-nil error")
		}
		if !errors.Is(r.Err, err) {
			t.Fatalf("expected err %v but got %T: %q", err, r.Err, r.Err.Error())
		}
	}
}

var recoverableTestErr = errors.New("recoverable test error")
var unrecoverableTestErr = errors.New("unrecoverable test error")

func TestFilms(t *testing.T) {
	t.Parallel()

	for _, test := range []TestCase{
		{
			Name: "happy path",
			Expect: []Expect{
				SuccessfulRoundTripFull(),
				DecodeEmptyFilmList,
			},
			Assert: []Assert{
				NilError,
			},
		},
		{
			Name: "is a GET call",
			Expect: []Expect{
				SuccessfulRoundTripFull(ValidateMethod(http.MethodGet)),
				DecodeEmptyFilmList,
			},
			Assert: []Assert{
				NilError,
			},
		},
		{
			Name: "retry works",
			Expect: []Expect{
				RetryErrRecoverable(true, ValidateErrNil),
				NextRetryDelay(0, 0),
				RoundTripError(recoverableTestErr),
				RetryErrRecoverable(true, ValidateErrIs(recoverableTestErr)),
				NextRetryDelay(1, 0),
				SuccessfulRoundTrip(ValidateMethod(http.MethodGet)),
				DecodeEmptyFilmList,
			},
			Assert: []Assert{
				NilError,
			},
		},
		{
			Name: "no retry works",
			Expect: []Expect{
				RetryErrRecoverable(true, ValidateErrNil),
				NextRetryDelay(0, 0),
				RoundTripError(unrecoverableTestErr),
				RetryErrRecoverable(false, ValidateErrIs(unrecoverableTestErr)),
			},
			Assert: []Assert{
				ErrIs(unrecoverableTestErr),
			},
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			c := gomock.NewController(t)
			defer c.Finish()
			m := NewMocks(c)

			for _, cond := range test.Expect {
				cond(m)
			}

			client := &Client{
				HTTPClient: &http.Client{
					Transport: m.RoundTripper,
				},
				BaseURL:         &url.URL{},
				FilmListDecoder: m.FilmListDecoder,
				RetryPolicy:     m.RetryPolicy,
			}
			list, err := client.FilmList(t.Context())
			result := Result{
				Err:      err,
				FilmList: list,
			}
			for _, check := range test.Assert {
				check(t, result)
			}
		})
	}
}
