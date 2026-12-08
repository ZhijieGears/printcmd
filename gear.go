package printcmd

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"runtime"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/printcmd/gen"
	"github.com/ZhijieGears/printcmd/labelize"
	"github.com/ZhijieGears/printcmd/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	renderer func() (renderer, error)
}

type renderer struct {
	r       *labelize.Renderer
	missing error
}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear on the data installed in dataDir. Everything it builds from code or data is a load unit
// registered in the returned Units (launchpad docs/platform/performance.md section 2): data packages, raw files
// and the models of c.Models through Units.Data, the rest through gearkit.Unit; nothing is built at package
// initialization.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	data, err := units.Data(dataDir, Manifest)
	if err != nil {
		return nil, nil, err
	}
	g := &Gear{renderer: gearkit.Unit(units, "labelize", func() (renderer, error) {
		b, err := data.File("labelize")
		if errors.Is(err, datapack.ErrMissing) {
			return renderer{missing: err}, nil
		}
		if err != nil {
			return renderer{}, err
		}
		r, err := labelize.New(b, runtime.GOMAXPROCS(0))
		return renderer{r: r}, err
	})}
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func Handler(g *Gear) (http.Handler, error) {
	srv, err := gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
	if err != nil {
		return nil, err
	}
	return srv, nil
}

func (g *Gear) GenerateLabel(_ context.Context, req *gen.LabelRequest) (*gen.GenerateLabelOK, error) {
	o, err := ops.LabelOptionsOf(req)
	if err != nil {
		return nil, err
	}
	out := make([]gen.CommandResult, len(req.Labels))
	for i, l := range req.Labels {
		out[i] = ops.GenerateLabel(o, l)
	}
	return &gen.GenerateLabelOK{Results: out}, nil
}

func (g *Gear) GenerateReceipt(_ context.Context, req *gen.ReceiptRequest) (*gen.GenerateReceiptOK, error) {
	o, err := ops.ReceiptOptionsOf(req)
	if err != nil {
		return nil, err
	}
	out := make([]gen.CommandResult, len(req.Receipts))
	for i, r := range req.Receipts {
		out[i] = ops.GenerateReceipt(o, r)
	}
	return &gen.GenerateReceiptOK{Results: out}, nil
}

func (g *Gear) Render(ctx context.Context, req *gen.RenderRequest) (*gen.RenderOK, error) {
	o, err := ops.RenderOptionsOf(req)
	if err != nil {
		return nil, err
	}
	rd, err := g.renderer()
	if err != nil {
		return nil, err
	}
	if rd.missing != nil {
		return nil, rd.missing
	}
	out := make([]gen.RenderResult, len(req.Values))
	for i, v := range req.Values {
		if out[i], err = ops.Render(ctx, rd.r, o, v); err != nil {
			return nil, err
		}
	}
	return &gen.RenderOK{Results: out}, nil
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	var p gearkit.Problem
	if re := (*ops.RequestError)(nil); errors.As(err, &re) {
		p = gearkit.Problem{Status: http.StatusBadRequest, Code: gearkit.CodeInvalidRequest, Detail: re.Detail}
	} else {
		p = gearkit.ProblemFor(ctx, err)
	}
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable, Detail: gen.NewOptString(p.Detail),
	}}
}
