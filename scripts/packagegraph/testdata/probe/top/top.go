package top

import "probe/bottom"

type Impl struct{}

func (Impl) Do() {}

type Decoy struct{}

func (Decoy) Do() {}

func work() {}

func Direct()               { bottom.Helper() }
func ViaInterface()         { bottom.Run(Impl{}) }
func Callback()             { bottom.Apply(func() { work() }) }
func MethodValue()          { bottom.Apply(Impl{}.Do) }
func Go()                   { go bottom.Helper() }
func Deferred()             { defer bottom.Helper() }
func Generic() int          { return bottom.Map[int](1) }
func UseDecoy() bottom.Doer { return Decoy{} }
