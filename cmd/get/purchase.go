package get

func init() {
	GetCmd.AddCommand(newMovementCommand("in", "in", "Get stock additions", "purchase", "purchases"))
}
