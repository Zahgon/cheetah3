Cheetah Template 3.4.1a1 for Go
===============================

Cheetah3 is a free and open source (MIT) template engine. This is its Go
implementation, the module ``github.com/CheetahTemplate3/cheetah-go``.

Cheetah compiles a template into the source of a Python module that defines a
template class, and runs it: placeholders, directive arguments and code blocks
are Python 3.12, and ``$a.b.c`` is looked up by NameMapper with autocalling. The
module carries its own implementation of that language, so a template renders
exactly as it does with the Python library on CPython 3.12, with the same
output, the same lookups and the same errors.


Templates are code
==================

Cheetah compiles a template into a program and runs it. Render only templates
you trust, never one built from user input; there is no sandbox.


Example
=======

.. code:: go

    package main

    import (
        "fmt"

        cheetah "github.com/CheetahTemplate3/cheetah-go"
    )

    func must(err error) {
        if err != nil {
            panic(err)
        }
    }

    func main() {
        must(cheetah.AddModule("shop", "class Item:\n"+
            "    def __init__(self, name, price):\n"+
            "        self.name = name\n"+
            "        self.price = price\n\n"+
            "    def label(self):\n"+
            "        return self.name.title()\n\n"+
            "items = [Item('tea', 3.5), Item('scones', 2.25)]\n"))
        shop, err := cheetah.Import("shop")
        must(err)
        items, err := cheetah.Attr(shop, "items")
        must(err)
        ns, err := cheetah.NewDict([]cheetah.Value{cheetah.String("products"), cheetah.String("customer")},
            []cheetah.Value{items, cheetah.String("Ann")})
        must(err)
        t, err := cheetah.NewTemplate(`Dear $customer,
    #set $total = 0
    #for $item in $products
      * $item.label: ${'%.2f' % $item.price}
    #set $total += $item.price
    #end for
    Total: $total
    `, cheetah.Options{SearchList: []cheetah.Value{ns}})
        must(err)
        out, err := t.Render()
        must(err)
        fmt.Print(out)
    }


prints::

    Dear Ann,
      * Tea: 3.50
      * Scones: 2.25
    Total: 5.75

Python modules added with ``AddModule`` are importable by templates
(``#import``, ``#from``, ``#extends``) and supply objects for search lists;
``AddTemplateModule`` compiles a template into an importable module, as the
``cheetah compile`` command does.


Where is CheetahTemplate3
=========================

Site:
https://cheetahtemplate.org/

News and changes:
https://cheetahtemplate.org/news.html

Development:
https://github.com/CheetahTemplate3


Testing
=======

::

    go vet ./...
    go test ./...
