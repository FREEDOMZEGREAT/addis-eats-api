package main

func (app *application) background(fn func()) {
	app.backgroundWG.Add(1)
	go func() {
		defer app.backgroundWG.Done()
		defer func() {
			if recover() != nil {
				app.logger.Error("background task panicked")
			}
		}()
		fn()
	}()
}
