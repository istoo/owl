package provider

import (
	"fmt"
	"strings"

	"github.com/istoo/owl/internal/settings"
)

// setModelRef saves id as the model a feature of an app's is put on
// ("provider/model", group/<id>), "" for the app's own choice; what names
// the feature in an error. A model owl doesn't serve now is kept all the
// same: the gateway leaves the feature where it is until one is.
func setModelRef(id, what string, field func(*settings.Settings) *string) error {
	id = strings.TrimSpace(id)
	if pid, model, ok := strings.Cut(id, "/"); id != "" && (!ok || pid == "" || model == "") {
		return fmt.Errorf("%s can't be put on %q: pick one of owl's models (provider/model)", what, id)
	}
	s := settings.Load()
	f := field(&s)
	if *f == id {
		return nil
	}
	*f = id
	if err := settings.Save(s); err != nil {
		return err
	}
	Changed()
	return nil
}
