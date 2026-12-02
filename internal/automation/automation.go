// Package automation manages the passive R&D prerequisite tech tree (sprocketry/pkg/dag)
// and firmware auto-buyer policy flags.
package automation

import (
	"github.com/weszeloos/sprocketry/pkg/dag"
)

// Controller manages the R&D research DAG and auto-buyer toggles.
type Controller struct {
	tree       *dag.Graph
	autoBuyers map[string]bool
}

// NewController initializes the canonical breadbored R&D prerequisite DAG.
func NewController() (*Controller, error) {
	g := dag.New()

	nodes := []struct {
		id      string
		prereqs []string
	}{
		{id: "rd_decoupling"},
		{id: "rd_polyfuse", prereqs: []string{"rd_decoupling"}},
		{id: "rd_spi_dma", prereqs: []string{"rd_polyfuse"}},
		{id: "rd_pid_governor", prereqs: []string{"rd_spi_dma"}},
		{id: "rd_rf_framing", prereqs: []string{"rd_pid_governor"}},
		{id: "rd_asic_routing", prereqs: []string{"rd_rf_framing"}},
	}

	for _, n := range nodes {
		if err := g.AddNode(n.id, n.prereqs...); err != nil {
			return nil, err
		}
	}

	return &Controller{
		tree:       g,
		autoBuyers: make(map[string]bool),
	}, nil
}

// Unlockable returns sorted R&D node IDs currently eligible to complete.
func (c *Controller) Unlockable() []string {
	return c.tree.Unlockable()
}

// Completed returns sorted completed R&D node IDs.
func (c *Controller) Completed() []string {
	return c.tree.Completed()
}

// State returns the current dag.NodeState of an R&D node.
func (c *Controller) State(id string) (dag.NodeState, error) {
	return c.tree.State(id)
}

// Complete marks an Unlockable R&D node as completed.
func (c *Controller) Complete(id string) error {
	return c.tree.Complete(id)
}

// RestoreCompleted hydrates completed R&D nodes from a save snapshot.
func (c *Controller) RestoreCompleted(ids []string) error {
	c.tree.Reset()

	for _, id := range ids {
		if err := c.tree.ForceComplete(id); err != nil {
			return err
		}
	}

	return nil
}

// SetAutoBuyer enables or disables automatic purchasing for a partID.
func (c *Controller) SetAutoBuyer(partID string, enabled bool) {
	c.autoBuyers[partID] = enabled
}

// AutoBuyerEnabled reports whether auto-buy is enabled for partID.
func (c *Controller) AutoBuyerEnabled(partID string) bool {
	return c.autoBuyers[partID]
}
