import 'package:analyzer/dart/element/type.dart';

/// The name a tracked-type signature is compared with: the alias name
/// when the type is spelled through a typedef, else the type's element
/// name, without type arguments or nullability.
String? typeNameOf(DartType? type) {
  if (type == null) return null;
  final alias = type.alias?.element.name;
  if (alias != null && alias.isNotEmpty) return alias;
  final name = type.element?.name;
  return name == null || name.isEmpty ? null : name;
}
