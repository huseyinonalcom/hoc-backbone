void _restricted() {}

void tracked() {
  Future<void>.value().then((_) {
    _restricted();
  });
}

void _helper() {
  () {
    _restricted();
  }();
}

void plain() {
  _helper();
}
