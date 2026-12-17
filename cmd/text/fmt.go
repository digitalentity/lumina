package text

import (
	"github.com/spf13/cobra"
	"lumina/internal/logx"
	"lumina/internal/manuscript"
	"lumina/internal/pandoc"
)

var fmtCmd = &cobra.Command{
	Use:   "fmt <target>",
	Short: "Format manuscript markdown using Prettier",
	Long: `Format src/<target>/manuscript.md in-place using Prettier
for consistent Markdown layout.`,
	Example: `  lumina text fmt paper1`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ms, err := manuscript.Load(args[0])
		if err != nil {
			return err
		}

		if err := pandoc.CheckPresent(ms.Runner, "prettier"); err != nil {
			return err
		}

		logx.Step("formatting manuscript source...")
		prettierArgs := append([]string{"--write"}, ms.RelSources()...)
		if err := ms.Runner.Run("prettier", prettierArgs, ms.Root); err != nil {
			return err
		}

		logx.Success("formatted manuscript source")
		return nil
	},
}

func init() {
	TextCmd.AddCommand(fmtCmd)
}
