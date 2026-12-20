// ignore_for_file: unused_local_variable

void dbQuery() {}

void Function() captureAndReturn() {
  var n = 0;
  final handle = dbQuery;
  return () {
    n += 1;
    handle();
    dbQuery();
  };
}

void mutateCaptured() {
  var n = 0;
  void inc() {
    n += 1;
  }

  inc();
}

void higherOrder(List<int> items) {
  items.map((x) {
    dbQuery();
    return x;
  }).toList();
  Future<void>.value().then((_) {
    dbQuery();
  });
  Stream<int>.fromIterable(items).listen((_) {
    dbQuery();
  });
}

void withTx(void Function() fn) {
  fn();
}

void inlineCallback() {
  withTx(() {
    dbQuery();
  });
}

void Function() makeQueryFn() {
  return () {
    dbQuery();
  };
}

void invokeReturned() {
  makeQueryFn()();
}

typedef LegacyFn = void Function();
typedef ModernFn = void Function();

void named() {}

class Box {
  void method() {
    named();
  }
}

extension BoxRun on Box {
  void run() {
    named();
  }
}

final LegacyFn handle = named;

void shapes() {
  handle();
  final box = Box();
  box.method();
  box.run();
  final tear = named;
  tear();
  named();
}
