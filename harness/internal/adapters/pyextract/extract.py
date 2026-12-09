import ast
import json
import os

SRC = "src"


def module_name(rel):
  parts = rel[:-3].split(os.sep)
  if parts[-1] == "__init__":
    parts = parts[:-1]
  return ".".join(parts)


def read_modules():
  trees = {}
  for root, _, names in os.walk(SRC):
    for name in names:
      if name.endswith(".py"):
        path = os.path.join(root, name)
        with open(path, encoding="utf-8") as handle:
          trees[module_name(os.path.relpath(path, SRC))] = (path, ast.parse(handle.read()))
  return trees


def package_of(name, path):
  if os.path.basename(path) == "__init__.py":
    return name
  return name.rpartition(".")[0]


def import_table(name, path, tree, known):
  """Map each local name to the dotted name it stands for, and list the modules imported."""
  names, imports = {}, []
  for node in ast.walk(tree):
    if isinstance(node, ast.Import):
      for alias in node.names:
        imports.append(alias.name)
        if alias.asname:
          names[alias.asname] = alias.name
        else:
          head = alias.name.split(".")[0]
          names[head] = head
    elif isinstance(node, ast.ImportFrom):
      origin = node.module or ""
      if node.level:
        pkg = package_of(name, path).split(".") if package_of(name, path) else []
        pkg = pkg[: len(pkg) - (node.level - 1)]
        origin = ".".join(pkg + ([node.module] if node.module else []))
      for alias in node.names:
        full = origin + "." + alias.name
        names[alias.asname or alias.name] = full
        imports.append(full if full in known else origin)
  return names, imports


def dotted(expr):
  if isinstance(expr, ast.Name):
    return expr.id
  if isinstance(expr, ast.Attribute):
    head = dotted(expr.value)
    return head + "." + expr.attr if head else None
  return None


def resolve(text, names, name):
  head, _, rest = text.partition(".")
  if head in names:
    return names[head] + ("." + rest if rest else "")
  return name + "." + text


def annotation_names(expr):
  if isinstance(expr, ast.Constant) and isinstance(expr.value, str):
    return annotation_names(ast.parse(expr.value, mode="eval").body)
  if isinstance(expr, (ast.Name, ast.Attribute)):
    return [dotted(expr)]
  if isinstance(expr, ast.Subscript):
    return annotation_names(expr.value) + annotation_names(expr.slice)
  if isinstance(expr, ast.BinOp):
    return annotation_names(expr.left) + annotation_names(expr.right)
  if isinstance(expr, ast.Tuple):
    return [n for item in expr.elts for n in annotation_names(item)]
  return []


def classes_of(name, tree, names):
  classes = {}
  for node in tree.body:
    if not isinstance(node, ast.ClassDef):
      continue
    bases = [resolve(dotted(b), names, name) for b in node.bases if dotted(b)]
    fields = []
    for stmt in node.body:
      if isinstance(stmt, ast.AnnAssign):
        fields += [resolve(n, names, name) for n in annotation_names(stmt.annotation)]
    classes[node.name] = {"bases": bases, "fields": fields}
  return classes


def main():
  trees = read_modules()
  modules = {}
  for name, (path, tree) in trees.items():
    names, imports = import_table(name, path, tree, trees)
    modules[name] = {
      "file": path.replace(os.sep, "/"),
      "imports": imports,
      "classes": classes_of(name, tree, names),
    }
  print(json.dumps({"modules": modules}))


main()
