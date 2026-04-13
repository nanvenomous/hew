package cmd

import (
	"log"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	wf "github.com/nanvenomous/hew/internal/workflow"
)

var workerCmd = &cobra.Command{
	Use:   "worker",
	Short: "Start the Temporal worker that runs agent tasks",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.Dial(client.Options{HostPort: temporalAddr})
		if err != nil {
			return err
		}
		defer c.Close()

		w := worker.New(c, wf.TaskQueue, worker.Options{})
		w.RegisterWorkflow(wf.BuildWorkflow)
		w.RegisterActivity(wf.DecomposePlanActivity)
		w.RegisterActivity(wf.RunAgentActivity)

		log.Printf("worker listening on task queue %q (temporal: %s)", wf.TaskQueue, temporalAddr)
		return w.Run(worker.InterruptCh())
	},
}

func init() {
	rootCmd.AddCommand(workerCmd)
}
