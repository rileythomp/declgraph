package example

func read(r Reader) Item     { return r.Read() }
func concrete(s *Store[int]) { s.Read(); s.Read() }

func a()      { b() }
func b()      { a() }
func shadow() { left := right; _ = left }

func use(s *Store[int]) { s.Read().hidden() }
