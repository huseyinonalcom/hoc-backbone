String greet(String name) {
  return 'hello ' + name;
}

class Greeter {
  String greet(String name) {
    return greet(name);
  }
}

void main() {
  print(Greeter().greet('dart'));
}
