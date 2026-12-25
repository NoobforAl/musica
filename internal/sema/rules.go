package sema

import "strings"

// Rules are the codes that allow can accept. The rules themselves are in the packages lint,
// analysis and listening, which build on this one. A test in package studio compares them.
var Rules = strings.Fields(`P101 P201 P202 P203 P204 P205 P206 P207 P208 P209 A101 T101 T102 T103 T104
	M101 M102 M103 M104 M105 M106 M107 M201 M202 M203 M204 M301 M302 M303 M304 M401 M402 M501 M502 M601
	S101 S102 S103 S104 S105`)
