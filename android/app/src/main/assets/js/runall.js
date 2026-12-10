// Runs every given provider at once; each one is raced against its own time limit, and its answer is handed to Kotlin
// the moment it arrives. Resolves when all have finished. The time limit is cleared as soon as a provider has answered:
// a timer left pending keeps the whole engine (and its slot in the search) busy until it fires.
globalThis.__runAll = function (jobs) {
  return globalThis.__all = Promise.all(jobs.map(function (j) {
    return new Promise(function (done) {
      var fin = false;
      var timer = null;
      function end(ok, v) { if (fin) return; fin = true; try { clearTimeout(timer); } catch (e) {} try { __emit(j.key, ok, String(v)); } catch (e) {} done(); }
      timer = setTimeout(function () { end(false, j.key + ' timed out'); }, j.timeout);
      try { __run(j.key, j.id, j.type, j.s, j.e, function (r) { end(true, r); }, function (m) { end(false, m); }); } catch (x) { end(false, String(x && x.message || x)); }
    });
  }));
};
