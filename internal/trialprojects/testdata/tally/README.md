# tally

Keeps the money of a household in one text file and tells where it went.

```
2024-03-01 Rent
    expenses:home      620.00
    assets:bank

2024-03-02 Market
    expenses:food       34.15
    assets:cash
```

An entry has a date, a title and at least two lines. One line may have no
amount: it gets what is missing, so that every entry adds up to zero.

## Install

    go install example.test/tally@latest

Ready builds for Windows, macOS and Linux are on the releases page.

## Use

    tally add "Market" expenses:food 34.15 assets:cash
    tally balance
    tally balance expenses
    tally month 2024-03
    tally check

The file is `~/tally.ledger`, or the one named by `TALLY_FILE` or `-f`.
