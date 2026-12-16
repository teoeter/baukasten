---
id: UC-002
title: Cancel an order
primary_actor: customer
---
# UC-002 Cancel an order

## Goal
The customer wants to cancel an order that has not been dispatched and receive the amount paid.

## Actors
- customer (primary)
- payment-provider

## Preconditions
- The customer has placed an order.

## Main flow
1. The customer asks to cancel the order.
2. The shop confirms that the order can still be cancelled.
3. The shop releases the reserved items.
4. The payment provider returns the amount paid to the customer.
5. The shop confirms the cancellation to the customer.

## Alternative flows
- 2a. The order has already been dispatched: the shop tells the customer how to return the items instead, and the use case ends.

## Postconditions
- The order is recorded as cancelled.
- The amount paid has been returned to the customer.

## Business rules
- BR-002
- BR-003
