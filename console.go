//go:build !windows

package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	err := run(func(s *server, srv *http.Server) error {
		fmt.Println("保存先", s.dir)
		fmt.Println("PC専用・共有禁止", "http://127.0.0.1:"+port+"/#key="+s.key)
		select {}
	})
	if err != nil {
		log.Fatal(err)
	}
}
