package smartrest_test

import (
	"encoding/json"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
)

func ExampleMessage() {
	msg := smartrest.Message(
		smartrest.Temperature(25),
		smartrest.CriticalAlarm("c8y_Overheat", "Too hot, stop"),
		smartrest.Row("measurement", "c8y_Water", "level", 3.2, "m"),
	)
	fmt.Println(msg.Topic)
	fmt.Println(string(msg.Payload))
	// Output:
	// s/us
	// 211,25
	// 301,c8y_Overheat,"Too hot, stop"
	// 200,c8y_Water,level,3.2,m
}

func ExampleParse() {
	// two operations, as a device receives them on s/ds
	records, err := smartrest.Parse([]byte("510,dev01\n511,dev01,\"echo \\\"hi\\\"\""))
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, op := range records {
		fmt.Printf("%s of %s %q\n", op.Name, op.Field("device"), op.Field("command"))
	}
	doc, err := json.Marshal(records[1])
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(doc))
	// Output:
	// restart of dev01 ""
	// command of dev01 "echo \"hi\""
	// {"id":"511","name":"command","device":"dev01","command":"echo \"hi\""}
}
