package bottom

func Helper() {}

type Doer interface{ Do() }

func Run(d Doer) { d.Do() }

func Apply(f func()) { f() }

func Map[T any](t T) T { return t }
