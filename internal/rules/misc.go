package rules

import (
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"container.vms", "Container and VM images", model.CatContainer, detectContainers})
	register(funcRule{"misc.trash", "Trash", model.CatMisc, detectTrash})
}

func detectContainers(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "container.vms", "Rancher Desktop VM", model.CatContainer, model.PlatNone, model.RiskReview, model.ActionDelete,
		c.HomePath("Library", "Application Support", "rancher-desktop", "lima"),
		"Container VM disk; re-created on next start (loses images)", "restart Rancher Desktop")
	out = c.Fixed(out, "container.vms", "Colima VM", model.CatContainer, model.PlatNone, model.RiskReview, model.ActionDelete,
		c.HomePath(".colima"), "Container VM disk; re-created on next start (loses images)", "colima start")
	out = c.Fixed(out, "container.vms", "minikube cache", model.CatContainer, model.PlatNone, model.RiskReview, model.ActionDelete,
		c.HomePath(".minikube", "cache"), "Kubernetes images cached for minikube", "minikube start")
	return out, nil
}

func detectTrash(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	trash := c.HomePath(".Trash")
	if Absent(trash) {
		return nil, nil
	}
	t := T("misc.trash", model.CatMisc, model.PlatNone, model.RiskDanger, model.ActionDelete, trash,
		"Trash", "Everything you already deleted; emptying it is permanent", "not recoverable")
	t.ReportOnly = true
	t.Hint = "Not managed by storaclaim: empty it from Finder when you are ready"
	out = append(out, t)
	return out, nil
}
