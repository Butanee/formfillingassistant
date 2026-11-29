// TianDanAssistant fills Word and Excel templates with the data typed in, one
// document per template, and remembers the schemes it did it for.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"formfilling/internal/app"
)

// version is replaced at build time: -ldflags "-X main.version=..."
var version = "0.1.0"

func main() {
	mygo.App.SetName("TianDanAssistant")
	a, err := app.New(version)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "文档表格批量填写助手",
			Width:     980,
			Height:    740,
			MinWidth:  840,
			MinHeight: 560,
			Content:   ui.View(a.View),
		})
		a.Attach(w)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
