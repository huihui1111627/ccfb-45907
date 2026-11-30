package main

import (
	"fmt"

	"oncall-sim/data"
	"oncall-sim/model"
	"oncall-sim/sim"
)

func main() {
	ds := data.Build()
	res := sim.Run(ds, data.StrategyConfig(ds.BaseConfig))
	for _, inc := range res.Incidents {
		if inc.Severity != model.SevCritical {
			continue
		}
		fmt.Println("====", inc.ID, inc.Title, "====")
		for _, ev := range inc.Timeline {
			fmt.Printf("%s %-8s hop%d %-6s %-8s %s | %s\n",
				ev.At.Format("15:04:05"), ev.Type, ev.Hop, ev.Role, ev.Channel,
				ev.PersonName, ev.Detail)
		}
		fmt.Println()
	}
}
