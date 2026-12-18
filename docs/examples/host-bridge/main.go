package main

import (
	"fmt"
	"log"

	"github.com/bluespada/qjs"
)

type Request struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Count  int    `json:"count"`
}

func main() {
	rt, err := qjs.New(qjs.Option{
		DisableFS:        true,
		DisableClock:     true,
		MaxExecutionTime: 5000,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	ctx := rt.Context()

	err = ctx.RegisterOp(qjs.Op{
		Name: "sum",
		Function: func(this *qjs.This) (*qjs.Value, error) {
			total := int32(0)
			for _, arg := range this.Args() {
				total += arg.Int32()
			}

			return this.Context().NewInt32(total), nil
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	jsRequest, err := qjs.ToJsValue(ctx, Request{Method: "GET", Path: "/health", Count: 3})
	if err != nil {
		log.Fatal(err)
	}
	ctx.Global().SetPropertyStr("request", jsRequest)
	jsRequest.Free()

	result, err := ctx.Eval("bridge.js", qjs.Code(`
		const total = sum(1, 2, 3);
		({
			method: request.method,
			path: request.path,
			count: request.count,
			total,
			request: request
		});
	`))
	if err != nil {
		log.Fatal(err)
	}
	defer result.Free()

	echoed := result.GetPropertyStr("request")
	defer echoed.Free()

	original, err := qjs.ToGoValue[Request](echoed)
	if err != nil {
		log.Fatal(err)
	}

	method := result.GetPropertyStr("method")
	defer method.Free()
	path := result.GetPropertyStr("path")
	defer path.Free()
	count := result.GetPropertyStr("count")
	defer count.Free()
	total := result.GetPropertyStr("total")
	defer total.Free()

	fmt.Printf(
		"%s %s count=%d total=%d roundtrip=%+v\n",
		method.String(),
		path.String(),
		count.Int32(),
		total.Int32(),
		original,
	)
}
