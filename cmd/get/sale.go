package get

func init() {
	GetCmd.AddCommand(newMovementCommand("out", "out", "Get stock deductions", "sale", "sales"))
}
