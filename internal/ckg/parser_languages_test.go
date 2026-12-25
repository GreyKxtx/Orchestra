package ckg

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

var parsedExts = strings.Fields(".go .py .ts .tsx .js .jsx .java .rs .c .h .cpp .cc .cxx .hpp .cs .kt .kts .scala .rb .php .ex .exs .swift")

// A query that names a node its grammar does not have finds nothing and says
// nothing: half of the languages were missing their classes, their calls or
// their packages that way.
func TestQueries_CompileAgainstTheirGrammars(t *testing.T) {
	for _, ext := range parsedExts {
		lang := sitterLanguageFor(ext)
		if lang == nil {
			t.Fatalf("%s: no grammar", ext)
		}
		all := queriesFor(ext)
		if len(all) < 3 {
			t.Errorf("%s: only %d queries", ext, len(all))
		}
		for _, q := range all {
			if _, err := sitter.NewQuery([]byte(q), lang); err != nil {
				t.Errorf("%s: %s\n%v", ext, q, err)
			}
		}
	}
}

// What the graph gets out of one file of each language: its types and
// functions, who calls what, and what it imports.
func TestParseSource_Languages(t *testing.T) {
	for _, tc := range []struct {
		file, src string
		pkg       string // the FQN of the file's package node, when it is declared
		symbols   []string
		calls     []string
		imports   []string
	}{
		{
			file: "a.go",
			src: `package app

import "fmt"

type Dog struct{}

func (d *Dog) Bark() { helper(); fmt.Println() }
func helper() {}
`,
			symbols: []string{"struct Dog", "method Dog.Bark", "func helper"},
			calls:   []string{"Dog.Bark > ex.com/m.helper", "Dog.Bark > fmt.Println"},
			imports: []string{"fmt"},
		},
		{
			file: "a.js",
			src: `import { setup } from './lib/setup'
export * from './more'
const util = require('./util')
export class Dog extends Animal {
  constructor(name) { super(name); this.wag(); }
  get age() { return years(this) }
  #grow() { count() }
  play = () => { helper(1) }
}
const Cat = class { purr() { helper(2) } }
function* walk() { yield step() }
export const arrow = async (x) => { helper(x) }
var old = function () { helper(4) }
function helper(x) { return x }
`,
			symbols: []string{"struct Dog", "struct Cat", "method Dog.constructor", "method Dog.age", "method Dog.#grow", "method Dog.play",
				"method Cat.purr", "func walk", "func arrow", "func old", "func helper"},
			calls: []string{"Dog.constructor > wag", "Dog.age > years", "Dog.#grow > count", "Dog.play > helper", "Cat.purr > helper",
				"walk > step", "arrow > helper", "old > helper"},
			imports: []string{"./lib/setup", "./more", "./util"},
		},
		{
			file: "a.jsx",
			src: `import React from 'react'
export class App extends React.Component {
  render() { return <Row onClick={() => this.save()} /> }
}
export function Row(props) { return <li>{format(props)}</li> }
`,
			symbols: []string{"struct App", "method App.render", "func Row"},
			calls:   []string{"App.render > save", "Row > format"},
			imports: []string{"react"},
		},
		{
			file: "a.tsx",
			src: `import { a } from './a'
export * from './b'
export abstract class Base<T> { abstract go(): void; run(): void { helper<T>() } }
interface Shape { area(): number }
enum Color { Red }
export class Dog extends Base<string> { go() { this.run() } play = () => { helper() } }
function* walk() { yield step() }
export function helper<T>(): void {}
`,
			symbols: []string{"struct Base", "interface Shape", "type Color", "struct Dog", "method Base.run", "method Dog.go", "method Dog.play", "func walk", "func helper"},
			calls:   []string{"Base.run > helper", "Dog.go > run", "Dog.play > helper", "walk > step"},
			imports: []string{"./a", "./b"},
		},
		{
			file: "pkg/a.py",
			src: `import os.path
import numpy as np
from util.text import clean
from . import mod
from .sib import x
from ..up import y

class Dog(Animal):
    @property
    def age(self): return self.years(1)
    async def bark(self, n):
        helper(n)

@deco
def helper(n): return Dog().bark(n)
`,
			symbols: []string{"struct Dog", "method Dog.age", "method Dog.bark", "func helper"},
			calls:   []string{"Dog.age > years", "Dog.bark > helper", "helper > Dog", "helper > bark"},
			imports: []string{"os.path", "numpy", "util.text", "pkg", "pkg.sib", "up"},
		},
		{
			file: "A.java",
			pkg:  "com.example.app",
			src: `package com.example.app;

import com.example.util.Format;
import com.example.other.*;

public class A implements Shape {
    enum Color { RED }
    interface Inner { void go(); }
    record Point(int x) { int sum() { return add(x); } }
    A() { setup(); }
    int area() { return this.bark(1); }
    static int bark(int n) { new B().run(); return Format.pad(n); }
}
class B { void run() { } }
`,
			symbols: []string{"struct A", "type Color", "interface Inner", "struct Point", "struct B",
				"method Inner.go", "method Point.sum", "method A.A", "method A.area", "method A.bark", "method B.run"},
			calls:   []string{"Point.sum > add", "A.A > setup", "A.area > bark", "A.bark > run", "A.bark > pad"},
			imports: []string{"com.example.util.Format", "com.example.other"},
		},
		{
			file: "a.kt",
			pkg:  "com.example.app",
			src: `package com.example.app

import com.example.util.format
import com.example.other.*

interface Shape { fun area(): Int }
enum class Color { RED }
class Dog(val name: String) : Shape {
    override fun area(): Int { return this.bark() }
    fun bark(): Int = helper(name)
    companion object { fun make() = Dog("x") }
}
object Single { fun go() { Dog("a").bark() } }
fun helper(n: String): Int { return format(n) }
`,
			symbols: []string{"interface Shape", "type Color", "struct Dog", "struct Single",
				"method Shape.area", "method Dog.area", "method Dog.bark", "method Dog.make", "method Single.go", "func helper"},
			calls:   []string{"Dog.area > bark", "Dog.bark > helper", "Dog.make > Dog", "Single.go > Dog", "Single.go > bark", "helper > format"},
			imports: []string{"com.example.util.format", "com.example.other"},
		},
		{
			file: "a.scala",
			pkg:  "com.example.app",
			src: `package com.example.app

import com.example.util.Format
import com.example.other._
import com.example.more.{A, B => C}

trait Shape { def area: Int }
object Store { def make(): Dog = open(1) }
class Dog(name: String) extends Shape {
  def area: Int = { this.bark(1) }
  def bark(n: Int): Int = { helper(n); Format.pad(n); gen[Int](n) }
}
enum Color { case Red }
def helper(n: Int): Int = n
`,
			symbols: []string{"interface Shape", "struct Store", "struct Dog", "type Color",
				"method Shape.area", "method Store.make", "method Dog.area", "method Dog.bark", "func helper"},
			calls:   []string{"Store.make > open", "Dog.area > bark", "Dog.bark > helper", "Dog.bark > pad", "Dog.bark > gen"},
			imports: []string{"com.example.util.Format", "com.example.other", "com.example.more"},
		},
		{
			file: "a.cs",
			pkg:  "Example.App",
			src: `using System;
using Example.Util;

namespace Example.App
{
    interface IShape { int Area(); }
    enum Color { Red }
    struct Point { int Sum() { return Helper.Add(1); } }
    record Person(string Name);
    class Dog : IShape
    {
        Dog() { Setup(); }
        public int Area() { return this.Bark(1); }
        int Bark(int n) { Make<int>(); items?.Clear(); return n; }
    }
}
`,
			symbols: []string{"interface IShape", "type Color", "struct Point", "struct Person", "struct Dog",
				"method IShape.Area", "method Point.Sum", "method Dog.Dog", "method Dog.Area", "method Dog.Bark"},
			calls:   []string{"Point.Sum > Add", "Dog.Dog > Setup", "Dog.Area > Bark", "Dog.Bark > Make", "Dog.Bark > Clear"},
			imports: []string{"System", "Example.Util"},
		},
		{
			file: "b.cs",
			pkg:  "Example.App",
			src: `namespace Example.App;

class Cat { void Purr() { Meow(); } void Meow() {} }
`,
			symbols: []string{"struct Cat", "method Cat.Purr", "method Cat.Meow"},
			calls:   []string{"Cat.Purr > Meow"},
		},
		{
			file: "a.rs",
			src: `use std::collections::HashMap;
use crate::store::{open, Store};
use crate::util::*;
use super::x as y;

pub struct Dog { name: String }
enum Color { Red }
trait Shape { fn area(&self) -> i32; }
impl Dog {
    fn new() -> Self { helper(); Dog::blank() }
    fn bark(&self) { self.wag(); }
}
impl Shape for Dog { fn area(&self) -> i32 { size(1) } }
struct Wrap<T>(T);
impl<T> Wrap<T> { fn get(&self) { make::<T>(); } }
fn helper() { Dog::new().bark(); }
`,
			symbols: []string{"struct Dog", "type Color", "interface Shape", "struct Wrap",
				"method Shape.area", "method Dog.new", "method Dog.bark", "method Dog.area", "method Wrap.get", "func helper"},
			calls:   []string{"Dog.new > helper", "Dog.new > blank", "Dog.bark > wag", "Dog.area > size", "Wrap.get > make", "helper > new", "helper > bark"},
			imports: []string{"std::collections::HashMap", "crate::store", "crate::util", "super::x"},
		},
		{
			file: "a.swift",
			src: `import Foundation

protocol Shape { func area() -> Int }
struct Point { func norm() -> Int { return square(1) } }
enum Color { case red; func hex() -> Int { return 0 } }
class Dog: Shape {
    init(name: String) { setup() }
    func area() -> Int { return self.bark(1) }
}
extension Dog { func play() { bark(2) } }
actor Box { func open() {} }
func square(_ n: Int) -> Int { let d = Dog(name: "x"); return d.bark(n) }
`,
			symbols: []string{"interface Shape", "struct Point", "type Color", "struct Dog", "struct Box",
				"method Shape.area", "method Point.norm", "method Color.hex", "method Dog.init", "method Dog.area", "method Dog.play", "method Box.open", "func square"},
			calls:   []string{"Point.norm > square", "Dog.init > setup", "Dog.area > bark", "Dog.play > bark", "square > Dog", "square > bark"},
			imports: []string{"Foundation"},
		},
		{
			file: "lib/shop.ex",
			src: `defmodule MyApp.Shop do
  alias MyApp.Mail
  import Enum, only: [map: 2]
  use GenServer

  def start(order) do
    Mail.send(order)
    check(order)
    order |> pack() |> MyApp.Track.follow(1)
  end

  defp check(order) when order != nil do
    if order, do: pack(order)
  end

  def pack(order), do: order
  def zero, do: 0
  defmacro twice(x), do: x
end

defprotocol Size do
  def size(x)
end

defimpl Size, for: Map do
  def size(x), do: map_size(x)
end
`,
			symbols: []string{"struct MyApp.Shop", "interface Size",
				"method MyApp.Shop.start", "method MyApp.Shop.check", "method MyApp.Shop.pack", "method MyApp.Shop.zero", "method MyApp.Shop.twice",
				"method Size.size", "method Size.size"}, // the protocol's and its implementation's
			calls: []string{"MyApp.Shop.start > MyApp.Mail.send", "MyApp.Shop.start > check", "MyApp.Shop.start > pack", "MyApp.Shop.start > MyApp.Track.follow",
				"MyApp.Shop.check > pack", "Size.size > map_size"},
			imports: []string{"MyApp.Mail", "Enum", "GenServer"},
		},
		{
			file: "a.rb",
			src: `require 'json'
require_relative 'lib/util'

module Shop
  class Dog < Animal
    def initialize(name)
      setup(name)
    end
    def self.make
      new('x')
    end
    def bark?(n)
      self.wag(n)
    end
    class << self
      def all; find(1); end
    end
  end
end
class Shop::Cat
  def purr = helper(1)
end
def helper(n)
  Shop::Dog.new(n).bark?(1)
end
`,
			symbols: []string{"struct Shop", "struct Dog", "struct Cat",
				"method Dog.initialize", "method Dog.make", "method Dog.bark?", "method Dog.all", "method Cat.purr", "func helper"},
			calls: []string{"Dog.initialize > setup", "Dog.make > new", "Dog.bark? > wag", "Dog.all > find", "Cat.purr > helper", "helper > new", "helper > bark?"},
		},
		{
			file: "a.php",
			pkg:  `Example\App`,
			src: `<?php
namespace Example\App;

use Example\Util\Format;
use Example\More\{Text, Num as N};

interface Shape { public function area(): int; }
trait Wags { function wag() { $this->move(); } }
enum Color: string { case Red = 'r'; }
class Dog implements Shape {
    public function __construct() { setup(); }
    public function area(): int { return $this->bark(1); }
    function bark($n) { self::make(); Format::pad($n); \Example\App\helper($n); return $n?->go(); }
}
function helper($n) { return $n; }
`,
			symbols: []string{"interface Shape", "struct Wags", "type Color", "struct Dog",
				"method Shape.area", "method Wags.wag", "method Dog.__construct", "method Dog.area", "method Dog.bark", "func helper"},
			calls:   []string{"Wags.wag > move", "Dog.__construct > setup", "Dog.area > bark", "Dog.bark > make", "Dog.bark > pad", "Dog.bark > helper", "Dog.bark > go"},
			imports: []string{`Example\Util\Format`, `Example\More`},
		},
		{
			file: "a.c",
			src: `#include <stdio.h>
#include "util/fmt.h"
struct point { int x; };
typedef struct { int y; } pair;
union either { int a; };
enum color { RED };
static int *first(void) { return make(); }
char **both(void) { return 0; }
int area(struct point *p) { struct point q; p->draw(1); return helper(p->x); }
`,
			symbols: []string{"struct point", "struct pair", "type either", "type color", "func first", "func both", "func area"},
			calls:   []string{"first > make", "area > draw", "area > helper"},
			imports: []string{"stdio.h", "util/fmt.h"},
		},
		{
			file: "a.cpp",
			src: `#include <vector>
#include "util/fmt.h"

namespace app {
class Dog : public Animal {
public:
  Dog() { setup(); }
  int area() const { return this->bark(1); }
  int bark(int n);
  template <typename T> T conv(T x) { return cast<T>(x); }
};
struct Point { int x; };
enum class Kind { A };
int Dog::bark(int n) { fmt::print("x"); return helper(n); }
Dog &pick() { return *make(); }
}
int helper(int n) { app::Dog d; return d.area(); }
`,
			symbols: []string{"struct Dog", "struct Point", "type Kind",
				"method Dog.Dog", "method Dog.area", "method Dog.conv", "method Dog.bark", "func pick", "func helper"},
			calls:   []string{"Dog.Dog > setup", "Dog.area > bark", "Dog.conv > cast", "Dog.bark > print", "Dog.bark > helper", "pick > make", "helper > area"},
			imports: []string{"vector", "util/fmt.h"},
		},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := t.TempDir()
			module := ""
			if strings.HasSuffix(tc.file, ".go") {
				module = "ex.com/m"
			}
			nodes, edges, _, err := ParseSource(context.Background(), module, root, filepath.Join(root, filepath.FromSlash(tc.file)), []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			short := map[string]string{}
			var symbols, calls, imports []string
			for _, n := range nodes {
				short[n.FQN] = n.ShortName
				if n.Kind != "package" {
					symbols = append(symbols, n.Kind+" "+n.ShortName)
				} else if tc.pkg != "" && n.FQN != tc.pkg {
					t.Errorf("package %q, want %q", n.FQN, tc.pkg)
				}
			}
			for _, e := range edges {
				switch e.Relation {
				case "calls":
					calls = append(calls, short[e.SourceFQN]+" > "+e.TargetFQN)
				case "imports":
					imports = append(imports, e.TargetFQN)
				}
			}
			same(t, "symbols", symbols, tc.symbols)
			same(t, "calls", calls, tc.calls)
			same(t, "imports", imports, tc.imports)
		})
	}
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("%s: %s is not in the file", what, g)
		}
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%s: %s is missing", what, w)
		}
	}
	if len(got) != len(want) && !t.Failed() {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}
